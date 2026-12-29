# syntax=docker/dockerfile:1

FROM node:22-alpine AS build
WORKDIR /app
RUN corepack enable
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
# nginx sends the compressed copies, see gzip_static in default.conf.template.
RUN pnpm build && \
    find dist -type f \( -name '*.html' -o -name '*.js' -o -name '*.css' -o -name '*.svg' \) -exec gzip -9 -k {} +

FROM nginxinc/nginx-unprivileged:1.29-alpine
# The last one makes the image find the DNS server for the template.
ENV API_UPSTREAM=api:8080 S3_UPSTREAM=s3:8333 THUMBNAIL_URL="" NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1
COPY default.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 8080
USER 101:101
