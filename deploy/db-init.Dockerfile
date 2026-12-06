FROM postgres:18.3

COPY auth-server/migration/schema.sql /seed/auth-schema.sql
COPY auth-server/migration/seed.sql /seed/auth-seed.sql
COPY mcp-db/migration/schema.sql /seed/mcp-schema.sql
