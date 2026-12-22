# The sign-in library

`make lib` puts Microsoft's MSALRuntime here, one file per platform this
build carries, from the pinned wheels in `scripts/msalruntime.txt`:
`<name>.gz` and `<name>.sha256`, the hash of the uncompressed file. The
files are not kept in git. A build without them carries no sign-in
library, and `tender token` says so.
