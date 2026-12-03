# Log_Scanner

로그 파일에서 지정한 키워드가 들어 있는 줄을 찾는 Go 프로그램입니다.
실행하면 두 가지 방식 중 하나를 고를 수 있습니다.

- Normal Mode: 파일을 처음부터 끝까지 한 줄씩 읽습니다.
- Abnormal Mode: 파일을 CPU 수만큼 나눠 고루틴으로 동시에 읽습니다. 각 워커는 첫 바이트가 자기 구간에 들어 있는 줄만 처리하므로 같은 줄이 두 번 나오거나 빠지지 않습니다.

## 설정

`config.json`은 프로그램을 실행한 디렉터리에서 읽습니다.

```json
{
    "target_log_path": "../Just_Some_News/logs/jsn.log",
    "keywords": ["ERROR", "FATAL", "FAILURE", "CRITICAL"],
    "log_pattern": "\\[(.*?)\\]\\s+(\\d+)\\s+:\\s+(.*)"
}
```

- `target_log_path`: 검사할 로그 파일. 실행 중에 다른 경로를 입력해 바꿀 수도 있습니다.
- `keywords`: 찾을 문자열 목록. 대소문자를 구분합니다.
- `log_pattern`: Abnormal Mode에서 찾은 줄의 내용을 나눌 때 쓰는 정규식입니다.

## 빌드와 실행

이 디렉터리에는 `go.mod`가 없습니다. 처음 한 번 모듈을 만든 뒤 빌드합니다.

```bash
cd Project/GO/Log_Scanner
go mod init logscanner
go build -o log-scanner .
./log-scanner
```

## 테스트

`chunk_test.go`는 Abnormal Mode의 결과를 Normal Mode의 순차 결과와 비교합니다.

- 무작위 로그 3,000개로 줄 중복과 누락이 없는지 확인
- CRLF 줄바꿈과 마지막 줄에 줄바꿈이 없는 경우를 섞은 무작위 로그 3,000개
- 경계 경우 6개: 예제 로그, 구간 끝이 줄 시작과 정확히 겹치는 경우, 마지막 줄 줄바꿈 없음, CRLF, 워커 수보다 작은 파일, 빈 파일

```bash
cd Project/GO/Log_Scanner
go mod init logscanner   # go.mod가 없을 때만
go test -count=1 -v .
```
