.PHONY: help dev-api dev-web build check docker-build up down logs ps restart sim firmware-check

help:
	@echo "InverterHub — perintah yang tersedia:"
	@echo "  make dev-api       Jalankan API Go (butuh PostgreSQL)"
	@echo "  make dev-web       Jalankan Vite dev server (proxy ke :8080)"
	@echo "  make build         Build binary Go + frontend"
	@echo "  make check         go vet + svelte-check"
	@echo "  make up            docker compose up -d --build"
	@echo "  make down          docker compose down"
	@echo "  make logs          Ikuti log semua container"
	@echo "  make sim           Simulator gateway (IH_URL & IH_TOKEN)"

dev-api:
	cd server && go run ./cmd/inverterhub

dev-web:
	cd web && npm run dev

build:
	cd server && CGO_ENABLED=0 go build -trimpath -o inverterhub ./cmd/inverterhub
	cd web && npm run build

check:
	cd server && go vet ./...
	cd web && npm run check

docker-build:
	docker compose build

up:
	docker compose up -d --build

down:
	docker compose down

restart:
	docker compose restart

logs:
	docker compose logs -f --tail=100

ps:
	docker compose ps

sim:
	python3 tools/simulator.py --url $${IH_URL:-http://localhost:8090} --token $${IH_TOKEN:?set IH_TOKEN} --interval 10

firmware-check:
	python3 -m py_compile firmware/esp32/main.py
