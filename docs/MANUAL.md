# TinPyUI Simple Manual

A simple, plain-language guide for users and AI assistants.

---

## 1. What is TinPyUI

TinPyUI is a lightweight framework for building user interfaces with Python.

You write clean Python code using `import tinpyui as tin`, and TinPyUI turns it into fast apps that run in a web browser, on desktop computers, or on mobile phones.

It combines three pieces:
1. Python frontend: You write your entire UI and logic in standard Python files like main.py.
2. Go compiler and hydrator: It reads your Python UI tree and creates a blueprint and a fast static HTML file.
3. Rust WebAssembly engine: It runs inside the browser or app, handles user clicks, updates text instantly, and draws graphics smoothly.

---

## 2. How It Works

Step 1. You write your app in a standard Python file such as main.py.

Step 2. The compiler reads your Python app and creates two main things:
- A blueprint file that lists all buttons, text, and layout items.
- An HTML file that loads immediately so the user never sees a blank screen.

Step 3. Every element in the HTML gets a unique identification number, like tin-node-1, tin-node-2.

Step 4. When the app opens, the Rust WebAssembly engine starts up, connects to the existing buttons and text on the screen, and listens for clicks. When a Signal changes, it updates only that specific item without reloading the page.

---

## 3. Essential Commands

To run live during development:
tinui main.py
This starts a local development server at localhost port 3000. When you change code, it updates live.

To build for production:
tinui build main.py -o dist
This builds the complete, ready-to-deploy website inside the dist folder.

To check for errors:
tinui check main.py
This checks your Python UI code for mistakes without creating any extra files on your disk.

To open as a desktop app:
tinui desktop main.py
or
python main.py
This opens your app inside a native desktop window on Windows, Mac, or Linux.

To export for mobile phones:
tinui build --mobile main.py
This creates an Android and iOS project ready for phone deployment.

---

## 4. How to Write an App

Here is a minimal counter application written in pure Python:

import tinpyui as tin

app = tin.App(title="My Counter App")
count = tin.Signal(0)

with app:
    with tin.Container(class_="p-8 flex flex-col items-center"):
        tin.Heading("My Counter App")
        tin.Text(text="Current count is {count}")
        tin.Button("Add 1", on_click=lambda: count.set(count.value + 1))

if __name__ == "__main__":
    app.run()

---

## 5. Important Rules for Developers and AI

Rule 1. Never delete the initial HTML. When the app boots, it connects to existing screen elements. It must never wipe the screen blank.

Rule 2. Every screen element has an ID formatted as tin-node followed by a number. Always use this ID format when referencing or updating nodes.

Rule 3. Always build directly with tinui build main.py -o dist. Never write extra scripts that edit or inject HTML or JavaScript after the compiler finishes.

Rule 4. The compiler must only write files to the folder requested by the user, such as the dist folder. It must not drop temporary files in the main project folder.

Rule 5. To run tests:
- Go compiler tests: run go test ./src/compiler/... ./src/agent/...
- Python tests: run python -m unittest discover -s tests with PYTHONPATH set to src
