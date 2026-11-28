# Goload

A simple http load tester using go.

## Features

- Worker pool
- Reusable connection
- Custom method, header, and body request
- Percentile metrics
- Support json output

## Installation & Build

Using `go v1.27.0` installed, run this command to build goload app.

```sh
go build
```

## Flags
- `-url` : Set target URL. Default `""`
- `-n` : Request count. Default `100`
- `-c` : Concurrency number, default `10`
- `-m` : HTTP request method. One of GET, POST, PUT, DELETE. Default `GET`
- `-timeout` : Request timeout. Default `10s`
- `-body` : Request body. Default `""`
- `-header` : Request header in `Key:Value` format. Default `""`
- `-o`: Output format. One of text or json. Default `text`

## Example

### Usage
```sh
./goload.exe -url http://localhost:5173 -n 1000 -c 100 -o json
```

### Output
```json
{
  "url": "http://localhost:5173",
  "total_requests": 1000,
  "concurrency": 100,
  "total_duration_seconds": 1.0198214,
  "requests_per_sec": 980.5638516704983,
  "fastest_seconds": 0.0528895,
  "slowest_seconds": 0.1777422,
  "average_seconds": 0.0993019592,
  "percentiles": {
    "p50": 0.0975662,
    "p90": 0.1287978,
    "p95": 0.1434078,
    "p99": 0.1721342
  },
  "status_codes": {
    "200": 1000
  },
  "errors": 0
}
```

## Testing
To run configured unit testing, run following command

```sh
go test -v ./...
```