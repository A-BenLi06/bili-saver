# Independent review probes, 2026-11-15

These are reproducible evidence for the [independent engineering review](../../2026-11-15-independent-review.md)
of commit `2424d1f2d688e438fcd044d64ac0cb2e25d7a38d`. They are not part of the
normal passing CI suite. No production archive or running service is needed.

```powershell
python docs/reviews/evidence/2026-11-15/run_probes.py
python docs/reviews/evidence/2026-11-15/run_probes.py --include-boundaries
```

The runner uses Go from the normal project tool setup, temporary databases and
loopback HTTP fixtures. It copies the `.go.txt` templates to Temp and uses Go's
`-overlay` option to add virtual test files. It does not edit, format or delete
application source files. Go's ordinary build/test caches may be updated.
The short-link test routes its fixture hostname to a local test server through
a test-only transport; it performs no external DNS or network requests.

The Go exit status is preserved: **1 is expected while defects remain**.
Seven test functions, with eight leaf scenarios, expose seven defects in the
default run on the review base. R3's enqueue probe now passes after concurrent
fix `3e3cb72`, independently revalidated during review. Do not treat a red review-probe run as a failure of the existing
development gate. After a corresponding fix, its regression candidate should
pass and can be incorporated into the maintained tests with the fix.

| Template | Review reference | Property checked |
| --- | --- | --- |
| `resolver_review.go.txt` | R1, R4 | Reject untrusted short-link hosts/redirects; report incomplete expansion |
| `collector_review.go.txt` | R2 | Empty or repeated-offset pages with `has_more=true` must not establish full coverage |
| `app_review.go.txt` | R3 | Failed archive enqueue must not complete/disable a once-only source |
| `server_review.go.txt` | R5 | Library deletion must invalidate settings revisions and stale updates |
| `store_review.go.txt` | R6 | Replacing an embedding must not retain another producer's provenance |
| `biliapi_review.go.txt` | R7 | A transient BUVID initialization error must not become cached false success |
| `archiveops_review.go.txt` | B1, optional | Manifest verification alone does not establish that all indexed bytes exist |
| `media_review.go.txt` | B2, optional | A writable hardlink can change origin bytes without a rebuild conflict |

The two optional boundary demonstrations assert stronger properties than the
current documented contract. Their failures are expected tradeoffs, **not new
undisclosed defects**. Choose copy mode and run archive `check` as documented.
They bring the complete run to nine functions and ten leaf scenarios.

R8 (cross-version `latest` ordering) is a static workflow finding and has no
remote publication probe. This runner creates no tags, images or releases.
