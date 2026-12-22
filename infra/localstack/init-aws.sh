#!/bin/bash
# O LocalStack executa este script quando fica pronto (pasta ready.d).
set -euo pipefail

awslocal dynamodb create-table \
  --table-name "$DYNAMODB_TABLE" \
  --attribute-definitions AttributeName=pk,AttributeType=S AttributeName=sk,AttributeType=S \
  --key-schema AttributeName=pk,KeyType=HASH AttributeName=sk,KeyType=RANGE \
  --billing-mode PAY_PER_REQUEST

awslocal dynamodb wait table-exists --table-name "$DYNAMODB_TABLE"
echo "Tabela $DYNAMODB_TABLE pronta"
