FROM alpine

WORKDIR /opt/yowking
COPY dist/ ./

ENV CACHE_ALL_BOOKS=true

CMD ["./rookworker"]
