# Install Xray Node

## One-click installation

The full Linux amd64 package includes the installer, an offline Docker image,
Xray Core 26.10.21, and GeoIP and GeoSite data. Go is not needed on the target
server. The installer uses the local Docker daemon and starts the service with
Docker Compose.

Download the matching files from the [release page](https://github.com/PapilioVPN/xray-node/releases/tag/v1.0.0) for offline installation. To build and test the package from a Linux amd64 checkout with Go 1.27.3, Docker with Compose, curl, unzip and jq:

    bash scripts/ci/package.sh

Put these three files from the release or **dist/** in the same directory on the target server:

- **xray-node-1.0.0-linux-amd64-install.sh**
- **xray-node-1.0.0-linux-amd64.tar.gz**
- **xray-node-1.0.0-linux-amd64.tar.gz.sha256**

To verify the copied installer as well, copy its **.sha256** file and run
**sha256sum -c xray-node-1.0.0-linux-amd64-install.sh.sha256**.

    sudo bash xray-node-1.0.0-linux-amd64-install.sh --yes --archive xray-node-1.0.0-linux-amd64.tar.gz

The installer uses **/opt/papiliovpn-xray-node**. To use an existing local Docker
daemon without sudo, pass **--directory** with a writable absolute path. The
operator's **compose.override.yml** is preserved. The installer verifies
readiness on **run/node.sock**, records diagnostics in **install.log**, and
restores the previous container configuration if a replacement fails to start.

The management socket is private to the service user. With sudo, the installer
uses the invoking user's UID and GID for the container. If run directly as root,
it uses UID and GID 65532. No management TCP port is opened.

## Version 1 compatibility

The supported release platform is Linux amd64. The compatibility baseline
is the documented HTTP **/v1** and management gRPC **nodev1** contracts.
The container and standalone packages expose the same API. Xray's native
configuration and private control socket are separate from that contract.

An existing alpha installation can use the new version's installer with the
same installation directory. The installer preserves **compose.override.yml**.
Reissue **Start** after the management service is replaced if the core should
be running.

## Management gRPC

Starting with **v0.1.0-alpha.2**, the package provides **run/node-grpc.sock** in addition
to the HTTP management socket. Older packages may be HTTP-only.
For the versioned gRPC contract and manual flags, see [gRPC](grpc.md).

## Start Xray

The installer starts the management service. A caller supplies the Xray
configuration in a separate request. With the default install directory:

    socket=/opt/papiliovpn-xray-node/run/node.sock
    curl -fsS --unix-socket "$socket" \
      -H 'Content-Type: application/json' --data '{"config":"{}"}' \
      http://localhost/v1/start

The reply contains **"started":true** when the core is ready. Restarting or
upgrading the management container does not replay the last Start request. Use
the [lifecycle API](lifecycle.md) for Start, Stop and logs.

## Run without Docker

The **-native.tar.gz** package has the Node executable, the pinned Xray
executable, GeoIP and GeoSite data, and a launcher. Verify and extract it, then
start both from the extracted directory:

    bundle=xray-node-1.0.0-linux-amd64-native.tar.gz
    sha256sum -c "$bundle.sha256"
    tar -xzf "$bundle"
    cd xray-node
    sha256sum -c MANIFEST.sha256
    XRAY_NODE_RUN_DIR="$(mktemp -d)" ./run.sh

To build only the Node executable from source, run **go install ./cmd/xray-node**
from the checkout. Supply a compatible Xray executable through **-xray** and
the management socket through **-socket**. Run **xray-node -help** for details.
