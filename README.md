# omniflash-sdk-go

Go SDK for [Gemini Omni Flash](https://omniflash.net/) — generate short video clips (with synchronized audio) and images using Google's **Gemini Omni Flash** family of models.

[Gemini Omni Flash](https://omniflash.net/) wraps the Omni Flash family (`seedance-2` for text/image → video + audio, `gpt-image-2` and `nano-banana-2` for text/image → image) behind one simple REST API.

## Install

```bash
go get github.com/beamtrace/omniflash-sdk-go
```

## Get an API key

Sign in at **[Gemini Omni Flash](https://omniflash.net/)**, open the account page, then create a `sk-…` token.

```bash
export OMNIFLASH_API_KEY=sk-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
```

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	omniflash "github.com/beamtrace/omniflash-sdk-go"
)

func main() {
	client, err := omniflash.NewClient("") // reads OMNIFLASH_API_KEY
	if err != nil {
		log.Fatal(err)
	}
	task, err := client.Run(
		context.Background(),
		omniflash.CreateTaskInput{
			ModelID:     "seedance-2",
			Prompt:      "a kettle whistles as steam rises, cozy kitchen, warm light",
			AspectRatio: "16:9",
		},
		omniflash.RunOptions{},
	)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(task.VideoURL)
	fmt.Println(task.AudioURL) // synchronized audio
}
```

### Lower level: create + poll

```go
task, err := client.CreateTask(ctx, omniflash.CreateTaskInput{
	ModelID: "gpt-image-2",
	Prompt:  "cyberpunk corgi, neon rim light",
})
// ...
task, err = client.GetTask(ctx, task.TaskID)
```

## Models

| `model_id`      | Modality           | Output                  |
| --------------- | ------------------ | ----------------------- |
| `seedance-2`    | text/image → video | `video_url` + `audio_url` |
| `gpt-image-2`   | text/image → image | `image_url`             |
| `nano-banana-2` | text/image → image | `image_url`             |

See the live model list on [Gemini Omni Flash](https://omniflash.net/).

## Links

- Website & account: [Gemini Omni Flash](https://omniflash.net/)
- API docs: <https://omniflash.net/api-docs>

## License

MIT
