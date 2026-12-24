FROM node:22-alpine

WORKDIR /srv
COPY server.js .

ENV PORT=2211
ENV DATA_FILE=/data/stats.json

EXPOSE 2211

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget -q --spider http://127.0.0.1:2211/healthz || exit 1

CMD ["node", "server.js"]
