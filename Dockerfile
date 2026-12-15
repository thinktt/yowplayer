FROM alpine

WORKDIR /opt/yowking
COPY dist/ ./

CMD ["./rookworker"]
