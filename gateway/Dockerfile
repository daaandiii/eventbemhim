# Gateway Eventbemhim: nginx-unprivileged sebagai satu-satunya pintu masuk (port 8080 di kontainer).
FROM nginxinc/nginx-unprivileged:1.30.6-alpine3.24@sha256:782bb89768cc87b7f95c18b95baa1af250e5d451f26794f59363540161147c01

LABEL org.opencontainers.image.vendor=eventbemhim \
      org.opencontainers.image.title=eventbemhim-gateway

# Hanya variabel berawalan GW_ yang disubstitusi ke template; $remote_addr dkk. tetap utuh.
ENV NGINX_ENVSUBST_FILTER=^GW_ \
    GW_TRUSTED_PROXY=172.30.17.1

USER root
# default.conf bawaan dihapus: bila envsubst gagal, /gw-healthz tidak ada sehingga healthcheck gagal.
RUN rm -f /etc/nginx/conf.d/default.conf
COPY nginx.conf /etc/nginx/nginx.conf
COPY snippets/ /etc/nginx/snippets/
COPY templates/ /etc/nginx/templates/
USER 101

EXPOSE 8080
