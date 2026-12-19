package mail

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
	"github.com/aws/smithy-go"
)

type ses struct {
	cfg    Config
	client *sesv2.Client
}

func newSES(ctx context.Context, cfg Config, client *http.Client, ambient bool) (*ses, error) {
	options := []func(*awsconfig.LoadOptions) error{
		awsconfig.WithRegion(cfg.SES.Region),
		awsconfig.WithHTTPClient(client),
	}
	if cfg.SES.AccessKeyID != "" || !ambient {
		options = append(options, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.SES.AccessKeyID, cfg.SES.SecretAccessKey, ""),
		))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return nil, fmt.Errorf("load AWS configuration: %w", err)
	}
	return &ses{cfg: cfg, client: sesv2.NewFromConfig(awsCfg)}, nil
}

func sesFault(err error, code string) Fault {
	if _, throttled := retry.DefaultThrottleErrorCodes[code]; throttled {
		return Throttled
	}
	var response *awshttp.ResponseError
	if errors.As(err, &response) && response.HTTPStatusCode() >= http.StatusInternalServerError {
		return Unavailable
	}
	return Refused
}

func (s *ses) Send(ctx context.Context, m Message) (string, error) {
	utf8 := aws.String("UTF-8")
	input := &sesv2.SendEmailInput{
		FromEmailAddress: aws.String(s.cfg.from()),
		Destination:      &types.Destination{ToAddresses: []string{m.To}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: &types.Content{Data: aws.String(m.Subject), Charset: utf8},
			Body: &types.Body{
				Html: &types.Content{Data: aws.String(m.HTML), Charset: utf8},
				Text: &types.Content{Data: aws.String(m.Text), Charset: utf8},
			},
			Headers: []types.MessageHeader{{Name: aws.String(RefHeader), Value: aws.String(m.ID)}},
		}},
		EmailTags: []types.MessageTag{{Name: aws.String(RefKey), Value: aws.String(m.ID)}},
	}
	if s.cfg.ReplyTo != "" {
		input.ReplyToAddresses = []string{s.cfg.ReplyTo}
	}
	if s.cfg.SES.ConfigurationSet != "" {
		input.ConfigurationSetName = aws.String(s.cfg.SES.ConfigurationSet)
	}
	out, err := s.client.SendEmail(ctx, input)
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) {
			return "", &SendError{Kind: SES, Fault: sesFault(err, apiErr.ErrorCode()), Detail: apiErr.ErrorCode() + ": " + apiErr.ErrorMessage()}
		}
		return "", fmt.Errorf("reach ses: %w", err)
	}
	return aws.ToString(out.MessageId), nil
}
