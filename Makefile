SHELL := /usr/bin/env bash

BUILD_DIR := simulator/build
SIM := $(BUILD_DIR)/casino-sim
ROUNDS ?= 200000
SEED ?= 42
STAKE ?= 100
PYTHON ?= 3.12
UV := uv
STATS := $(UV) run --project stats --extra dev
RUN := bash ./scripts/run_experiment.sh

DASHBOARD := dashboard
NPM ?= npm
DASHBOARD_STAMP := $(DASHBOARD)/node_modules/.package-lock.json

.PHONY: bootstrap build stats-setup test lint-sim board-test board-run \
	demo demo-slots demo-roulette demo-dice demo-biased clean \
	dashboard-install dashboard-dev dashboard-build dashboard-preview

bootstrap: build stats-setup

build:
	cmake -S simulator -B $(BUILD_DIR) -DCMAKE_BUILD_TYPE=Release
	cmake --build $(BUILD_DIR) -j

stats-setup:
	$(UV) sync --project stats --extra dev --python $(PYTHON)

test: build stats-setup
	$(STATS) pytest

board-test:
	cd board && go test ./...

board-run:
	cd board && go run .

demo-slots: bootstrap
	$(RUN) slots slots_fair --rounds $(ROUNDS) --seed $(SEED) --stake $(STAKE)

demo-roulette: bootstrap
	$(RUN) roulette roulette_red_fair --rounds $(ROUNDS) --seed $(SEED) --stake $(STAKE) --bet red

demo-dice: bootstrap
	$(RUN) dice dice_fair --rounds $(ROUNDS) --seed $(SEED) --stake $(STAKE)

demo: demo-slots demo-roulette demo-dice

demo-biased: bootstrap
	$(RUN) slots slots_house_biased --rounds $(ROUNDS) --seed $(SEED) --stake $(STAKE) --paytable 10,15,25,50,92,225
	$(RUN) roulette roulette_red_biased --rounds $(ROUNDS) --seed $(SEED) --stake $(STAKE) --bet red --color-weights 1.05,1,1
	$(RUN) dice dice_house_biased --rounds $(ROUNDS) --seed $(SEED) --stake $(STAKE) --outcome-weights 20,6,14

dashboard-install: $(DASHBOARD_STAMP)

$(DASHBOARD_STAMP): $(DASHBOARD)/package-lock.json
	$(NPM) ci --prefix $(DASHBOARD)
	@touch $(DASHBOARD_STAMP)

dashboard-dev: dashboard-install
	$(NPM) run dev --prefix $(DASHBOARD)

dashboard-build: dashboard-install
	$(NPM) run build --prefix $(DASHBOARD)

dashboard-preview: dashboard-build
	$(NPM) run preview --prefix $(DASHBOARD)

clean:
	rm -rf $(BUILD_DIR) $(DASHBOARD)/dist
	rm -f data/*.csv data/*.json reports/*.json reports/*.md

.PHONY: board-integration board-up board-down board-browser
board-integration:
	bash scripts/test-board.sh

board-up:
	bash scripts/board-stack.sh up

board-down:
	bash scripts/board-stack.sh down

board-browser:
	python3 scripts/board-browser.py
