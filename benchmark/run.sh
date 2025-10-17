# 测试远程链接
ab -n 100 -c 10 -T "application/json" -p benchmark/url.json http://127.0.0.1:8000/detector/detect

# 测试本地文件
ab -n 100 -c 10 -T "application/json" -p benchmark/file.json http://127.0.0.1:8000/detector/detect