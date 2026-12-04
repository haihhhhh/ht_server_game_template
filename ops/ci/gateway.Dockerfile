FROM scratch
COPY gateway /gateway
USER 65532:65532
# 网关地址从部署时挂载的 JSON 读取，凭据由运行环境提供。
ENTRYPOINT ["/gateway"]
CMD ["-config", "/etc/ht/gateway.json"]
