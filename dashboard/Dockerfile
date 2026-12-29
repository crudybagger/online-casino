# Build from the repository root: podman build -f dashboard/Dockerfile -t localhost/casino-dashboard:local .
FROM docker.io/library/node:22-alpine AS build
WORKDIR /src/dashboard
COPY dashboard/package.json dashboard/package-lock.json ./
RUN npm ci
COPY dashboard/ ./
COPY reports/ /src/reports/
RUN npm run build

FROM docker.io/nginxinc/nginx-unprivileged:1.27-alpine
COPY dashboard/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dashboard/dist/ /usr/share/nginx/html/
EXPOSE 8080