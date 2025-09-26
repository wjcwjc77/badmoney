# 按照最小并发选择worker，复现劣币驱逐良币现象
# 使用并发调用，让不同worker的并发数产生差异

# 创建临时文件存储结果
TEMP_FILE=$(mktemp)

for i in {1..60}; do 
    curl -s -o /dev/null -w "%{http_code}\n" \
    -X POST 'http://localhost:8080/work?algo=least' \
    -H 'Content-Type: application/json' \
    -d '{"data":"t"}' >> "$TEMP_FILE" &
done 

# 等待所有请求完成
wait

# 统计结果
echo "least策略结果统计:"
sort "$TEMP_FILE" | uniq -c

# 清理临时文件
rm "$TEMP_FILE"