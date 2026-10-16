# syntax=docker/dockerfile:1

# ---- build: Vite + React (glibc, bukan alpine) ----
FROM node:24.22.0-bookworm-slim@sha256:a5f4366e834695d5f363b920c104953a535d3a9864d1bdf74566a0ebe01daee5 AS build
WORKDIR /src
ENV CI=true \
    NPM_CONFIG_FUND=false \
    NPM_CONFIG_AUDIT=false \
    NPM_CONFIG_UPDATE_NOTIFIER=false
COPY package.json package-lock.json ./
RUN --mount=type=cache,target=/root/.npm \
    npm ci
COPY . .
# Konfigurasi publik SPA (bukan rahasia), dibakar ke bundle saat build oleh Vite.
# Compose meneruskannya dari .env: PDP_CONTROLLER_NAME, PDP_CONTACT_EMAIL, CERT_OFFICIAL.
ARG VITE_PDP_CONTROLLER_NAME=""
ARG VITE_PDP_CONTACT_EMAIL=""
ARG VITE_CERT_OFFICIAL="false"
ENV VITE_PDP_CONTROLLER_NAME=${VITE_PDP_CONTROLLER_NAME} \
    VITE_PDP_CONTACT_EMAIL=${VITE_PDP_CONTACT_EMAIL} \
    VITE_CERT_OFFICIAL=${VITE_CERT_OFFICIAL}
RUN npm run build

# ---- runtime: nginx tanpa root, listen 8080, siap read_only (tmp di /tmp) ----
FROM nginxinc/nginx-unprivileged:1.30.6-alpine3.24@sha256:782bb89768cc87b7f95c18b95baa1af250e5d451f26794f59363540161147c01 AS runtime
LABEL org.opencontainers.image.vendor=eventbemhim \
      org.opencontainers.image.title=eventbemhim-web \
      org.opencontainers.image.description="Frontend SPA EventBEMHIM (Vite + React) di nginx-unprivileged"
ENV NGINX_ENTRYPOINT_QUIET_LOGS=1
# Konfigurasi lengkap di nginx.conf (tidak memakai conf.d, yang di compose berupa tmpfs kosong).
COPY nginx.conf /etc/nginx/nginx.conf
COPY --from=build /src/dist /usr/share/nginx/html
EXPOSE 8080
STOPSIGNAL SIGQUIT
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
  CMD ["wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/healthz"]
