SHELL := /usr/bin/env bash

BUILD_DIR := simulator/build
SIM := $(BUILD_DIR)/casino-sim
ROUNDS ?= 200000
SEED ?= 42
STAKE ?= 100
PYTHON ?= 3.12
UV := uv
STATS := $(UV) run --project stats --extra dev
RUN := ./scripts/run_experiment.sh

.PHONY: bootstrap build stats-setup test lint-sim \
	demo demo-slots demo-roulette demo-dice demo-biased clean

bootstrap: build stats-setup

build:
	cmake -S simulator -B $(BUILD_DIR) -DCMAKE_BUILD_TYPE=Release
	cmake --build $(BUILD_DIR) -j

stats-setup:
	$(UV) sync --project stats --extra dev --python $(PYTHON)

test: build stats-setup
	$(STATS) pytest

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

clean:
	rm -rf $(BUILD_DIR)
	rm -f data/*.csv data/*.json reports/*.json reports/*.md
