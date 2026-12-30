FROM node:24-alpine

WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .

ARG ROTATOR_PORT=8787
ARG FRONTEND_PORT=5173
ARG VITE_API_BASE_URL
ENV FRONTEND_PORT=${FRONTEND_PORT}
RUN VITE_API_BASE_URL="${VITE_API_BASE_URL:-http://localhost:${ROTATOR_PORT}}" npm run build

EXPOSE ${FRONTEND_PORT}
CMD ["sh", "-c", "exec node node_modules/vite/bin/vite.js preview --host 0.0.0.0 --port \"$FRONTEND_PORT\""]
