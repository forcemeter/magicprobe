#!/bin/env sh

go build -o magicprobe main.go

for file in ~/Downloads/media.*; do
    if [ -f "$file" ]; then
        echo "Processing $file"
        ./magicprobe detect --file $file --json
    fi
done

urls=("https://www.baidu.com/img/PCtm_d9c8750bed0b3c7d089fa7d55720d6cf.png \
https://content-management-files.canva.cn/473d8bb6-a4d2-46e4-8a42-f1501f7fb120/canva_brand_video.mp4 \
https://img.alicdn.com/imgextra/i4/O1CN01FkPVN41NSeVtYH0Qq_!!6000000001569-2-tps-168-168.png \
https://cloud.video.taobao.com/vod/AVnkBDKiYdJFkIM7LfHspmrVcHFoYSG1dP_i8_NJJX0.mp4")
for url in $urls; do
    echo "Processing $url"
    ./magicprobe detect --url $url --json
done

curl --request POST \
  --url http://127.0.0.1:8000/detector/detect \
  --header 'Content-Type: application/json' \
  --data '{
	"url": "https://content-management-files.canva.cn/473d8bb6-a4d2-46e4-8a42-f1501f7fb120/canva_brand_video.mp4"
}'

curl --request POST \
  --url http://127.0.0.1:8000/detector/upload \
  --form "file=@/Users/shuhai/Downloads/media.jpeg"

curl --request POST \
  --url http://127.0.0.1:8000/detector/upload \
  --form "file=@/Users/shuhai/Downloads/media.m4v"
