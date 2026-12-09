# NeoDPI

[ByeDPI](https://github.com/hufrea/byedpi) client.

**Language | Язык**

<details>
<summary>🇷🇺 <b>Русский</b></summary>

### Запуск (Linux)

1. Клонируйте репозиторий

2. Скомпилируйте:

```bash
mkdir -p build/bin && \
go build -o build/neodpi . && \
curl -sL https://github.com/hufrea/byedpi/releases/download/v0.17.3/byedpi-17.3-x86_64.tar.gz | tar -xz -C build/bin ciadpi-x86_64
```

3. Запустите (рут не требуется):

```bash
cd ./build && ./neodpi
```

4. Пользуйтесь. Надеюсь, вы разберётесь 🙏

</details>

<details open>
<summary>🇬🇧 <b>English</b></summary>

### Start (Linux)

1. Clone repo

2. Compile:

```bash
mkdir -p build/bin && \
go build -o build/neodpi . && \
curl -sL https://github.com/hufrea/byedpi/releases/download/v0.17.3/byedpi-17.3-x86_64.tar.gz | tar -xz -C build/bin ciadpi-x86_64
```

3. Run (No root required):

```bash
cd ./build && ./neodpi
```

4. Use it. Hope you guys figure it out 🙏

</details>

### License

Distributed under the MIT License. See [LICENSE](LICENSE) for more information.
