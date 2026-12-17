#!/bin/bash

(
    cd src;
    jspacker -o ../index.html -H index.html -b . -i /index.html -P -n -c -C -M '["terser", "-m", "--compress", "pure_getters,passes=3", "--ecma", "2020", "--comments", "false"]';
)

declare size="$(stat -c %s index.html)";

if command -v zopfli > /dev/null; then
	zopfli -m index.html;
	rm -f index.html;
else
	gzip -f -9 index.html;
fi;

declare time="$(stat -c %Y index.html.gz)"

cat > frontend.go <<HEREDOC
//go:build !dev

package frontend

// File automatically generated with ./embed.sh

import (
	_ "embed"
	"time"

	"vimagination.zapto.org/httpembed"
)

//go:embed index.html.gz
var indexHTML []byte

const (
	uncompressedSize = $size
	lastModifiedTime = $time
)

var Index = httpembed.HandleBuffer("index.html", indexHTML, uncompressedSize, time.Unix(lastModifiedTime, 0)) //nolint:gochecknoglobals,lll
HEREDOC