FROM node:24-alpine AS build
WORKDIR /app
ENV NEXT_TELEMETRY_DISABLED=1
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN CHAT_STANDALONE=1 npm run build

FROM node:24-alpine
WORKDIR /app
<<<<<<< HEAD
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
=======
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000 CHAT_PROTO_DIR=/app/proto
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=chat_proto --chown=node:node . ./proto
>>>>>>> origin/feature/message-and-event
USER node
EXPOSE 3000
CMD ["node", "server.js"]
