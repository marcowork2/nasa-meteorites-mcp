# Security

Please report a vulnerability in private, with **Report a vulnerability** on the
Security tab of this repository. Do not open a public issue. The latest release
gets fixes.

## What the server can do

- It makes outgoing HTTPS requests to three fixed hosts: `data.nasa.gov`,
  `raw.githubusercontent.com` and `ssd-api.jpl.nasa.gov`. No tool input can
  change the host.
- It writes only its own cache folder.
- It listens on no port and needs no credentials.
- Downloads have a size limit, and the public copy of the dataset is verified
  with a checksum.

Names in the dataset are passed to the assistant as data. The official NASA
source has no checksum, because its content may change.
