.PHONY: dev run build test prod clean apk apk-install

dev:
	wails3 dev

build:
	wails3 build

run: build
	wails3 task run

test:
	wails3 task test

apk:
	wails3 task android:apk

apk-install: apk
	adb install -r ./bin/Thoth-Mobile-arm64.apk

prod:
	wails3 package

clean:
	rm -rf bin frontend/dist frontend/bindings .task
