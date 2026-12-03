# 1. Buat database cms (lewati jika sudah ada)
psql -U postgres -h localhost -p 5432 -c "CREATE DATABASE cms;"

# 2. Import snapshot ke database cms
pg_restore -U postgres -h localhost -p 5432 --no-owner --no-privileges --clean --if-exists -d cms cms_dev_snapshot.dump