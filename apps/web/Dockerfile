FROM node:22-alpine AS deps

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22-alpine AS builder

WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .

ARG IDENTITY_SERVICE_URL=http://identity-service:8081
ARG MEMBER_SERVICE_URL=http://member-service:8082
ARG ORGANIZATION_SERVICE_URL=http://organization-service:8083
ARG EVENT_SERVICE_URL=http://event-service:8084
ARG ATTENDANCE_SERVICE_URL=http://attendance-service:8085
ARG DASHBOARD_SERVICE_URL=http://dashboard-service:8086

ENV NEXT_TELEMETRY_DISABLED=1 \
    IDENTITY_SERVICE_URL=${IDENTITY_SERVICE_URL} \
    MEMBER_SERVICE_URL=${MEMBER_SERVICE_URL} \
    ORGANIZATION_SERVICE_URL=${ORGANIZATION_SERVICE_URL} \
    EVENT_SERVICE_URL=${EVENT_SERVICE_URL} \
    ATTENDANCE_SERVICE_URL=${ATTENDANCE_SERVICE_URL} \
    DASHBOARD_SERVICE_URL=${DASHBOARD_SERVICE_URL}

RUN npm run build

FROM node:22-alpine AS runner

RUN apk add --no-cache wget \
    && addgroup -S nodejs \
    && adduser -S nextjs -G nodejs

WORKDIR /app
ENV NODE_ENV=production \
    NEXT_TELEMETRY_DISABLED=1 \
    PORT=3000 \
    HOSTNAME=0.0.0.0

COPY --from=builder --chown=nextjs:nodejs /app/.next/standalone ./
COPY --from=builder --chown=nextjs:nodejs /app/.next/static ./.next/static

USER nextjs
EXPOSE 3000

CMD ["node", "server.js"]
