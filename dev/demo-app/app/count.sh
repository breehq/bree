#!/bin/sh
su postgres -c "psql -h 127.0.0.1 -d demo -tAc 'SELECT count(*) FROM widgets'"
