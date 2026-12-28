# Releases

[Download a release](https://github.com/bpradana/pipec/releases) · [Install from source](guide.md#install) · [Publish a release](#publish-a-release)

## v1.3.1 draft

- Fixed a planner bug in v1.2.0 and v1.3.0 that skipped the command after a frequency ranking, including rankings followed by `head`.
- Preserved file boundaries for line readers and checked separate file operands in `verify`. Use `cat` first to keep raw concatenation.
- Preserved jq object order and fixed overlapping whole-word grep matches.
- Restored live output from gzip and `tr -d`. Saved `-i` paths now work from other directories.
- Sorting in other locales and complex jq object queries may now require installed tools. Check `pipec explain` before using `--native-only`.

## Verify and install

Download the desired archive or package plus `checksums.txt` and `checksums.bundle` from the same release into an empty directory. Set `TAG` to the exact release tag and `FILE` to the downloaded filename. On Linux with cosign and GNU coreutils, run

```sh
cosign verify-blob --bundle checksums.bundle \
  --certificate-identity "https://github.com/bpradana/pipec/.github/workflows/release.yml@refs/tags/$TAG" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt &&
awk -v file="$FILE" '$2 == file' checksums.txt | sha256sum -c -
```

On macOS, substitute `shasum -a 256 -c -` for `sha256sum -c -`. Stop if either verification fails. The signature authenticates the checksum manifest and covers each artifact by its digest. macOS archives do not carry Apple notarization.

- **Archive** — Extract it into a clean directory and run `sh install.sh`. The default prefix is `~/.local`.
- **DEB or RPM** — Install the verified local package with your distribution’s package manager.

Check `pipec version` after installation. To roll back an archive install, verify the previous release and rerun its installer with the same prefix.

## Publish a release

1. Run the [packaging workflow](../.github/workflows/release.yml) manually. Review the snapshot artifacts in Actions.
2. Push a new stable tag in the form `vX.Y.Z`. Leave existing tags unchanged.
3. Check the GitHub Release for Linux and macOS archives (amd64 and arm64), Linux DEB and RPM packages, the checksum manifest and its signature bundle. The workflow tests the host archive and verifies the signed manifest before publishing.
4. Review and test the [Homebrew formula](../Formula/pipec.rb) update separately. Actions needs permission to open the pull request. Stable builds follow the merged formula. Use `--HEAD` for development builds.
