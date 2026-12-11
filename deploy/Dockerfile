FROM scratch
COPY xray-node/bin/xray-node /bin/xray-node
COPY xray-node/bin/xray /bin/xray
COPY xray-node/share/xray/ /usr/local/share/xray/
COPY ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
USER 65532:65532
WORKDIR /run/xray-node
ENTRYPOINT ["/bin/xray-node"]
CMD ["-xray", "/bin/xray", "-assets", "/usr/local/share/xray", "-socket", "/run/xray-node/node.sock", "-grpc-socket", "/run/xray-node/node-grpc.sock"]
