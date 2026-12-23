# Preview a ticket at another paper width

**Why:** people want to see how a ticket looks on 58 and 80 mm paper without a second printer, a restart
or a new job.

**Goal:** a 58 / 80 mm selector in the detail panel and an optional `width` parameter in the API.

**Not included:** changing the printer's width, other paper sizes, storing the width in each job, showing
both widths side by side.

## Behavior

- `GET /api/jobs/{id}` and `GET /api/jobs/{id}/png` accept `?width=58` or `?width=80`. Without it they use
  the printer's width, as before. Any other value is a 400.
- The selector starts at the printer's width each time a ticket is opened. It changes the receipt, the
  text, the warnings about what did not fit and the `.png` download. The wall does not change.
- It draws the same bytes on other paper: a ticket composed for 48 columns wraps on 58 mm.

## Steps

1. API parameter → `internal/web` tests: image width, text, warnings, default and bad values.
2. Selector in the detail panel → check in the real UI.
3. README and in-app help (en, es) → vet and full tests.
