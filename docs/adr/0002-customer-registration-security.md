# ADR 0002: Customer registration security choices

- Status: Accepted
- Date: 2026-12-14

## Decisions

### Password hashing: Argon2id, RFC 9106 parameters

Argon2id with m = 64 MiB, t = 3, p = 4, a 16-byte salt and a 32-byte key
(RFC 9106 §4, second recommended option), encoded as a PHC string. The
parameters are code constants, not configuration, so weakening them needs a
reviewed change. Hashes record their own parameters, so the costs can be
raised later without breaking existing accounts.

Hashing is memory-hard, so concurrency is capped (`PASSWORD_HASH_CONCURRENCY`,
default 4, so 256 MiB peak). Excess requests wait, bounded by their context.

### Password policy: NIST SP 800-63B

The policy is 12–128 characters with no composition rules, and the password
must not equal the email. Passwords are NFKC-normalized before hashing.
**The login flow must apply the same normalization.**

### Email uniqueness

Emails are trimmed and lower-cased. Uniqueness is enforced by a database
unique constraint, not a pre-check, so concurrent registrations are safe.
The password is hashed before the insert, which keeps "already registered"
responses from returning noticeably faster than successful ones.

### Account enumeration (accepted risk)

A duplicate email returns `409 EMAIL_ALREADY_REGISTERED`, which reveals that
the address has an account. The enumeration-safe alternative (always 202 and
notify the address owner by email) needs an email provider, which is not yet
integrated. Mitigation: per-IP rate limiting. Revisit when email delivery
exists.

### Rate limiting

There is an in-memory, per-instance, per-IP token bucket on the registration
route (default 5/min, burst 5). The client IP comes from the TCP peer address,
never from `X-Forwarded-For`.

Known limits:

- N instances allow N× the rate.
- Behind a reverse proxy all clients share one IP. Before deploying behind
  a proxy, add trusted-proxy IP extraction and move to a shared (Redis)
  limiter.

### Request hardening

- Body capped at 8 KiB.
- `application/json` only.
- Unknown fields rejected (prevents mass assignment).
- A single JSON object only.
- No CORS headers until trusted origins are defined.
- Security headers on every response.
