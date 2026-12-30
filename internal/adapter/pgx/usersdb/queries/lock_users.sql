-- Serialises setup and the last-Super-Admin checks until the transaction ends.
SELECT pg_advisory_xact_lock(hashtext('statusy.users'));
