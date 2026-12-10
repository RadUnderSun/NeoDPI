# NeoDPI

[ByeDPI](https://github.com/hufrea/byedpi) client.

### Start

1. Clone repo

2. Compile:

```bash
go mod tidy
go get golang.org/x/net/proxy
```

Linux

```bash
mkdir -p build/linux/bin && \
go build -o build/linux/neodpi . && \
curl -sL https://github.com/hufrea/byedpi/releases/download/v0.17.3/byedpi-17.3-x86_64.tar.gz | tar -xz -C build/linux/bin ciadpi-x86_64
```

Windows

```bash
mkdir -p build/win/bin && \
GOOS=windows GOARCH=amd64 go build -o build/win/neodpi.exe . && \
curl -sL https://github.com/hufrea/byedpi/releases/download/v0.17.3/byedpi-17.3-x86_64-w64.zip -o byedpi.zip && \
unzip -j byedpi.zip "ciadpi.exe" -d build/win/bin/ && \
rm byedpi.zip
```

3. Run (No root required):

```bash
cd ./build && ./neodpi
```

4. Use it. Hope you guys figure it out 🙏

</details>

### License

Distributed under the MIT License. See [LICENSE](LICENSE) for more information.
