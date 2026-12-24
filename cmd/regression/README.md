# Production canary contracts

The public CloseRoom response uses status `end`; PostgreSQL retains the internal
room lifecycle status `closed`. Verify both layers with their own contracts.

Closed-room presence checks count online human players. An AI roster entry's
`online` flag records actor readiness, not a network connection. The room and
match must still be closed/ended, with no online humans or open history.

For deployment diagnostics, also check that the tested room has no active
player-session leases or Gateway sessions. Presence records can remain cached
with `online: false` for one hour; their existence is not live presence.

Database verification must remain read-only. The normal executor continues to
reject a REGRESSION_POSTGRES_DSN account with write privileges.
