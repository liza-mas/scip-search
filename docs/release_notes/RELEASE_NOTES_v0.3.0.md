# scip-search v0.3.0

`scip-search` v0.3.0 adds `reroot`, which copies a SCIP index under a different metadata project root so another checkout of the same tree, such as a git worktree, can use an existing index without re-running the language indexer.

---

## Highlights

- New `reroot` command rewrites only `metadata.project_root` of a SCIP index
- Query output from a re-rooted index prints the new `project_root` and otherwise matches the source index
- Output is written atomically; failures leave any existing output file unchanged
- Exit status `4` is now documented as a general validation error, shared by `aggregate-index` and `reroot`

---

## New Command: reroot

```bash
scip-search reroot \
  --index /home/me/Workspace/the-repo/go.scip \
  --project-root /home/me/Workspace/the-repo/.worktrees/task-1 \
  --out /home/me/Workspace/the-repo/.worktrees/task-1/go.scip
```

`reroot` sets `metadata.project_root` to the file URI of `--project-root`. Documents, relative paths, symbols, occurrences, external symbols, and tool info are semantically unchanged. The output is re-encoded, so it is not necessarily byte-identical to the input apart from the project root.

`--project-root` accepts an absolute filesystem path or `file://` URI. It is not checked for existence.

`--out` is written through a temporary file in the output directory followed by a rename. `--index` is read through one open file, so another process may replace it by rename while `reroot` runs.

`aggregate-index` cannot serve this purpose: it rejects an input whose comparable project root differs from the aggregate project root.

---

## Validation and Exit Codes

- Malformed command lines, including a missing, duplicate, or unknown flag and a missing or relative `--project-root`, exit `2`
- Unreadable or invalid input SCIP files exit `3`
- An `--out` path that resolves to, or is the same file as (including through symlinks), the `--index` path exits `4`

Every failure leaves any existing output file unchanged.

---

## Fixes

- `aggregate-index` now rejects an `--out` path that reaches an input index through a symlink, bind mount, or hard link with exit `4`; previously only identical absolute paths were rejected, so the input could be replaced.

---

## Upgrade Notes

- `scip-search --help` lists `reroot`; callers can probe for it there to detect support.
- The help label for exit status `4` changed from `aggregate validation error` to `validation error`. The status values are unchanged.

---

## Known Limitations

- `reroot` does not check that `--project-root` contains the indexed files; a re-rooted index lags its source tree exactly as the input index did.

---

## Documentation

- **README** (`README.md`): CLI syntax, example, and a new Re-rooting section with the exit-code contract
