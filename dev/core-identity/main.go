// Command core-identity writes the dev core's credentials for Substrate into a directory:
// ca.pem (Substrate's service CA), router.pem (a router client certificate, its issuer and key,
// from a PodCertificateRequest for the atenet-client identity), and ateapi.token.
// In production the core gets these from its own pod certificate and projected token.
package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	authv1 "k8s.io/api/authentication/v1"
	certsv1 "k8s.io/api/certificates/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/uuid"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/utils/ptr"
)

const (
	namespace     = "ate-system"
	requester     = "bree-core-dev"
	routerSA      = "atenet-client"
	apiSA         = "ate-client"
	apiAudience   = "api.ate-system.svc"
	podSigner     = "podidentity.podcert.ate.dev/identity"
	serviceSigner = "servicedns.podcert.ate.dev/identity"
	liveBundles   = "podcert.ate.dev/canarying=live"
)

func main() {
	kubeContext := flag.String("context", "kind-bree-dev", "kubeconfig context")
	out := flag.String("out", ".dev/core-identity", "output directory")
	flag.Parse()
	if err := run(context.Background(), *kubeContext, *out); err != nil {
		fmt.Fprintln(os.Stderr, "core-identity:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, kubeContext, out string) error {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, &clientcmd.ConfigOverrides{CurrentContext: kubeContext}).ClientConfig()
	if err != nil {
		return err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return err
	}

	ctbs, err := cs.CertificatesV1().ClusterTrustBundles().List(ctx, metav1.ListOptions{LabelSelector: liveBundles})
	if err != nil {
		return fmt.Errorf("listing ClusterTrustBundles: %w", err)
	}
	var ca, clientRoots []byte
	for _, b := range ctbs.Items {
		switch b.Spec.SignerName {
		case serviceSigner:
			ca = append(ca, []byte(b.Spec.TrustBundle)...)
		case podSigner:
			clientRoots = append(clientRoots, []byte(b.Spec.TrustBundle)...)
		}
	}
	if len(ca) == 0 {
		return fmt.Errorf("no live trust bundle for %s", serviceSigner)
	}
	if err := write(out, "ca.pem", ca); err != nil {
		return err
	}

	chain, keyPEM, err := routerCert(ctx, cs)
	if err != nil {
		return err
	}
	// The issuer goes with the chain so TLS clients can match the router's accepted CAs.
	full := append([]byte(chain), clientRoots...)
	if err := write(out, "router.pem", append(full, keyPEM...)); err != nil {
		return err
	}

	tok, err := cs.CoreV1().ServiceAccounts(namespace).CreateToken(ctx, apiSA, &authv1.TokenRequest{
		Spec: authv1.TokenRequestSpec{Audiences: []string{apiAudience}, ExpirationSeconds: ptr.To(int64(24 * 3600))},
	}, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("minting the ateapi token: %w", err)
	}
	return write(out, "ateapi.token", []byte(tok.Status.Token))
}

func routerCert(ctx context.Context, cs *kubernetes.Clientset) (string, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", nil, err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return "", nil, err
	}
	pcrs := cs.CertificatesV1().PodCertificateRequests(namespace)
	created, err := pcrs.Create(ctx, &certsv1.PodCertificateRequest{
		ObjectMeta: metav1.ObjectMeta{GenerateName: requester + "-", Namespace: namespace},
		Spec: certsv1.PodCertificateRequestSpec{
			SignerName:           podSigner,
			PodName:              requester,
			PodUID:               uuid.NewUUID(),
			ServiceAccountName:   routerSA,
			ServiceAccountUID:    uuid.NewUUID(),
			NodeName:             types.NodeName(requester),
			NodeUID:              uuid.NewUUID(),
			MaxExpirationSeconds: ptr.To(int32(24 * 3600)),
			StubPKCS10Request:    csr,
		},
	}, metav1.CreateOptions{})
	if err != nil {
		return "", nil, fmt.Errorf("creating the PodCertificateRequest: %w", err)
	}
	defer pcrs.Delete(context.Background(), created.Name, metav1.DeleteOptions{})

	var chain string
	err = wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, 2*time.Minute, true, func(ctx context.Context) (bool, error) {
		got, err := pcrs.Get(ctx, created.Name, metav1.GetOptions{})
		if err != nil {
			return false, err
		}
		for _, c := range got.Status.Conditions {
			if c.Status != metav1.ConditionTrue {
				continue
			}
			switch c.Type {
			case certsv1.PodCertificateRequestConditionTypeIssued:
				chain = got.Status.CertificateChain
				return true, nil
			case certsv1.PodCertificateRequestConditionTypeDenied, certsv1.PodCertificateRequestConditionTypeFailed:
				return false, fmt.Errorf("%s: %s", c.Type, c.Message)
			}
		}
		return false, nil
	})
	if err != nil {
		return "", nil, fmt.Errorf("waiting for the router certificate: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return "", nil, err
	}
	return chain, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}

// Readers may be using the old file, so each is replaced whole.
func write(dir, name string, data []byte) error {
	tmp := filepath.Join(dir, "."+name+".new")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}
