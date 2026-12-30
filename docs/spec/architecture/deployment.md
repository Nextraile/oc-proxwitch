# Deployment — Always Separate

| Aspect | Value |
| :--- | :--- |
| Backend port | `8787` |
| Frontend dev port | `5173` |
| Frontend production | Static build served by its own server |
| Dev communication | Vite proxy `/api` → `http://localhost:8787` (no CORS needed) |
| Production communication | Frontend `VITE_API_BASE_URL` → backend URL |
| CORS | Backend middleware, `CORS_ALLOWED_ORIGINS` comma-separated |
| No `embed.FS` | Frontend not bundled into Go binary |
