-- Built-in platform services (user/tenant/audit) are no longer persisted in the
-- registry: they're merged into the discovery catalog in-memory at read time
-- (registry.ListEnabled), so they're always present, never installable, and
-- never shown on the admin Services page. Remove any rows left over from when
-- they were seeded into the services table.
DELETE FROM services WHERE service_id IN ('user', 'tenant', 'audit');
