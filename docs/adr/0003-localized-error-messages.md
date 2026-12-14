# ADR 0003: Localized error messages

- Status: Accepted
- Date: 2026-12-14

## Context

Customers in several markets need error messages in their own language,
starting with English and Arabic. Before this change the domain wrote
English sentences directly into validation errors. That mixed presentation
into the business layer, and a client that translated codes itself had to
hardcode limits such as "12 characters".

## Decision

1. **The domain returns codes, not text.** A `Violation` carries `Field`,
   `Code` and numeric `Params` (for example `{"min": 12}`). It has no message.
2. **Translation happens at the edge.** `responses.Error` looks up
   `error.<CODE>` and `violation.<field>.<CODE>`, falling back to the generic
   `violation.<CODE>`, in the catalog of the request's language.
3. **Catalogs are JSON files embedded in the binary** (`internal/shared/i18n/locales/<bcp47>.json`).
   - Plural messages use CLDR plural categories, via `golang.org/x/text/feature/plural`.
     Arabic needs six forms: zero, one, two, few, many and other.
   - Numbers are formatted with the language's conventions (Arabic-Indic
     digits for `ar`).
   - This adds no new dependency: `golang.org/x/text` was already used.
4. **Language negotiation.**
   - The `Locale` middleware matches `Accept-Language` against the supported
     languages, falling back to English.
   - It sets `Content-Language` and `Vary: Accept-Language`.
   - Headers over 512 bytes are ignored.
   - Once login exists, the customer's stored `language` preference should
     win over the header (`Bundle.For`).
5. **Both styles of client are served.** Responses contain the translated
   `message`, plus `code`, `field` and `params`, which never change with the
   language.
6. **Missing translations cannot ship.**
   - `i18n.NewBundle` refuses to start if any catalog lacks a key, has an
     extra key, or uses an unknown placeholder.
   - Tests trigger every API error code and every domain violation and
     check that each has text in every language.
7. **What is not translated:**
   - Logs stay English, because they are for engineers.
   - Field names and codes are machine keys.
   - The JSON decoder's technical message (`json: unknown field "status"`)
     is logged, not returned.

## Consequences

- **Adding a language means adding one JSON file.** Adding an error code
  means adding a key to every catalog; CI enforces it.
- **The API change is additive:** `params` is new, and `message` wording
  changed. Clients that matched on English `message` text must switch to
  `code` (they should never have relied on it).
- **Arabic uses Arabic-Indic digits** (١٢) because that is the CLDR default
  for `ar`. If a market prefers Western digits, support region-specific
  catalogs (for example `ar-MA`) or a numbering-system preference.
- **The `en` catalog is the reference.** Its wording should be reviewed by
  product and UX, and the `ar` wording by a native speaker before launch.
