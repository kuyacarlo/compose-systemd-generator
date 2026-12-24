NAME = compose-systemd-generator
GENERATOR_DIR ?= /usr/local/lib/systemd/user-generators

build:
	go build -o $(NAME) .

install: build
	install -Dpm 0755 $(NAME) $(DESTDIR)$(GENERATOR_DIR)/$(NAME)

test:
	go test -v ./...

clean:
	rm -f $(NAME)
