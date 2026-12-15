# goboard

## Introduction

## How-to

### Build

Go 1.26 and Node.js 24.19 are the supported build toolchains.

```sh
git clone https://github.com/dguihal/goboard
cd goboard
make
```

Run the Go unit and functional tests with:

```sh
make test
```

With a server running, exercise the API end to end with:

```sh
make api-smoke
```

The smoke test accepts `BASE_URL`, `TEST_USER`, `TEST_PASSWORD`, `TEST_MESSAGE`
and `ADMIN_TOKEN`. When `ADMIN_TOKEN` is provided, the temporary test user is
deleted automatically.

### Configure

### Run

### Dockerfile

Support for MaxHistorySize, BackendTimeZone, CookieDuration and ADMIN_TOKEN environment variables (-e)

**ADMIN_TOKEN has to be set (no default).**

Usage:

`git clone https://github.com/dguihal/goboard`

`cd goboard`

`docker build -t goboard:latest .`

#### With data out of docker instance (Let you upgrade easily without losing your data)

Create a data volume (To store db data)
`docker volume create goboard_data`

Run (Beware of your ADMIN_TOKEN : It's the key to protect your admin rights)
`docker run -p 8080:8080 -v goboard_data:/var/lib/goboard -e ADMIN_TOKEN=somekindofverylongstring goboard`

#### With data inside the docker instance (Beware : Destroying your image destroys data)

`docker run -p 8080:8080 -e ADMIN_TOKEN=somekindofverylongstring goboard`
