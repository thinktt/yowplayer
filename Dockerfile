FROM alpine

RUN apk add --no-cache wine 

ENV WINEDEBUG=-all
ENV XDG_RUNTIME_DIR=/tmp
RUN wineboot --init

COPY dist /opt/yowking/
WORKDIR /opt/yowking
RUN if [ -d king350-calibration ]; then \
      apk add --no-cache nodejs && \
      apk add --no-cache --virtual .calibration-build npm && \
      npm ci --omit=dev --no-audit --no-fund --prefix king350-calibration && \
      npm cache clean --force && \
      apk del .calibration-build; \
    fi

ENV ENG_CMD="/usr/bin/wine enginewrap.exe"
ENV GIN_MODE=release
CMD ["./kingworker"]
