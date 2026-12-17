.PHONY: all install user-install user-uninstall devel-install devel-uninstall clean watch build po-pot po-update codecheck eslint typecheck test test-browser test-browser-image

all: build

build:
	npm ci
	npm run build

watch:
	npm run watch

install:
	rm -rf $(DESTDIR)/usr/local/share/cockpit/comquad
	mkdir -p $(DESTDIR)/usr/local/share/cockpit/comquad
	cp -r dist/* $(DESTDIR)/usr/local/share/cockpit/comquad/

user-install:
	rm -rf ~/.local/share/cockpit/comquad
	mkdir -p ~/.local/share/cockpit/comquad
	cp -r dist/* ~/.local/share/cockpit/comquad/

user-uninstall:
	rm -rf ~/.local/share/cockpit/comquad

devel-install: build
	mkdir -p ~/.local/share/cockpit
	ln -sfn $$(pwd)/dist ~/.local/share/cockpit/comquad

devel-uninstall:
	rm -f ~/.local/share/cockpit/comquad

clean:
	rm -rf dist node_modules

eslint:
	npm run eslint

codecheck:
	npm run typecheck
	npm run eslint

test:
	npm test

po-pot:
	@echo "Extracting strings to po/comquad.pot..."
	@mkdir -p po
	xgettext --language=JavaScript --keyword=_ --from-code=UTF-8 \
		--package-name=cockpit-comquad \
		--msgid-bugs-address=https://github.com/Inoriol/comquad/issues \
		-o po/comquad.pot \
		$$(cat po/POTFILES.in)
	@echo "Generated po/comquad.pot"

po-update: po-pot
	@for lang in $$(cat po/LINGUAS 2>/dev/null | grep -v '^#'); do \
		if [ -f "po/$$lang.po" ]; then \
			echo "Updating po/$$lang.po..."; \
			msgmerge --update --backup=none "po/$$lang.po" po/comquad.pot; \
		else \
			echo "Creating po/$$lang.po..."; \
			msginit -i po/comquad.pot -o "po/$$lang.po" -l $$lang --no-translator 2>/dev/null || \
			cp po/comquad.pot "po/$$lang.po"; \
		fi; \
	done

test-browser-image:
	podman build -t cockpit-comquad-test:latest -f test/browser/Containerfile ../..

test-browser: test-browser-image build
	- podman rm -f cockpit-comquad-test 2>/dev/null || true
	podman run -d --name cockpit-comquad-test --privileged \
		--cgroupns=host \
		-v /sys/fs/cgroup:/sys/fs/cgroup:rw \
		-v $(shell cd .. && pwd):/workspace:z \
		cockpit-comquad-test:latest /sbin/init
	@echo "Waiting for systemd..."
	podman exec cockpit-comquad-test /bin/bash -c " \
		for i in $$(seq 1 90); do \
			state=$$(systemctl is-system-running 2>/dev/null || true); \
			case \"$$state\" in running|degraded) break;; esac; \
			sleep 1; \
		done"
	podman exec cockpit-comquad-test /bin/bash -c " \
		set -e; \
		/vm.install; \
		python3 /test-comquad.py"
	@status=$$?; podman rm -f cockpit-comquad-test >/dev/null; exit $$status
