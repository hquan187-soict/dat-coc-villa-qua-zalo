#!/bin/sh
(
  MOCK_PORT=8181 node demo/mock_api.mjs
  echo "Mock API stopped, shutting down Next.js" >&2
  # PID 1 may still be starting up and ignore SIGTERM until Next installs its handler.
  while kill -TERM "$$"; do sleep 1; done
) &
exec node apps/host-admin/server.js
