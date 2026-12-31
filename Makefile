# ForgeADE Blood — build, test & macOS .app bundle packaging.

.DEFAULT_GOAL := help
.SHELLFLAGS := -eu -o pipefail -c

# Locate blood even when ~/.blood/bin is not on PATH.
BLOOD := $(shell command -v blood 2>/dev/null || ls $(HOME)/.blood/bin/blood /opt/homebrew/bin/blood /usr/local/bin/blood 2>/dev/null | head -1)
export PATH := $(dir $(BLOOD)):$(HOME)/.blood/bin:$(PATH)

ENTRY        := forge_ade_blood.main
NATIVE_BIN   := build/forge-ade-blood
NATIVE_APP   := build/ForgeADE-Blood.app
PLIST        := packaging/Info.plist
ICON_ICNS    := assets/icons/icons.icns

CODESIGN_IDENTITY ?= $(shell security find-identity -v -p codesigning 2>/dev/null | sed -n 's/.*"\(Apple Development:[^"]*\)".*/\1/p' | head -n1)
ifeq ($(strip $(CODESIGN_IDENTITY)),)
CODESIGN_IDENTITY := -
endif

.PHONY: help
help: ## Show available targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

.PHONY: check
check: ## Typecheck & ownership check (blood check)
	$(BLOOD) check

.PHONY: test
test: ## Run all Blood tests (blood test)
	$(BLOOD) test

.PHONY: native build
native: ## Build release native binary
	@mkdir -p build
	$(BLOOD) build $(ENTRY) --release -o $(NATIVE_BIN)

build: native ## Alias for native

.PHONY: native-dev build-dev
native-dev: ## Build dev native binary (faster compile)
	@mkdir -p build
	$(BLOOD) build $(ENTRY) --dev -o $(NATIVE_BIN)

build-dev: native-dev ## Alias for native-dev

.PHONY: native-app build-app
native-app: native ## Build self-contained signed macOS .app bundle
	@rm -rf $(NATIVE_APP)
	@mkdir -p $(NATIVE_APP)/Contents/MacOS \
		$(NATIVE_APP)/Contents/Resources/assets/icons
	cp $(NATIVE_BIN) $(NATIVE_APP)/Contents/MacOS/forge-ade-blood
	chmod +x $(NATIVE_APP)/Contents/MacOS/forge-ade-blood
	cp $(PLIST) $(NATIVE_APP)/Contents/Info.plist
	cp $(ICON_ICNS) $(NATIVE_APP)/Contents/Resources/AppIcon.icns
	cp -R assets/fonts $(NATIVE_APP)/Contents/Resources/assets/
	cp -R assets/avatars $(NATIVE_APP)/Contents/Resources/assets/
	cp -R assets/subagent_avatars $(NATIVE_APP)/Contents/Resources/assets/
	cp -R assets/icons/tabler $(NATIVE_APP)/Contents/Resources/assets/icons/
	cp -R assets/theme $(NATIVE_APP)/Contents/Resources/assets/
	cp -R assets/sounds $(NATIVE_APP)/Contents/Resources/assets/
	cp assets/hero.png $(NATIVE_APP)/Contents/Resources/assets/
	@find $(NATIVE_APP) -name '.DS_Store' -delete
	xattr -cr $(NATIVE_APP) 2>/dev/null || true
	codesign --force --deep -s "$(CODESIGN_IDENTITY)" $(NATIVE_APP)
	@echo "signed with: $(CODESIGN_IDENTITY)"
	@echo "bundle: $(NATIVE_APP)"

build-app: native-app ## Alias for native-app

.PHONY: open-app
open-app: native-app ## Build and launch the macOS .app bundle
	open $(NATIVE_APP)

.PHONY: run
run: native-dev ## Build (dev) and run desktop binary directly
	./$(NATIVE_BIN)

.PHONY: clean
clean: ## Remove build artifacts
	rm -rf build
