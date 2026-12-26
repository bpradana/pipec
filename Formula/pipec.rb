class Pipec < Formula
  desc "Run and compile Unix pipelines"
  homepage "https://github.com/bpradana/pipec"
  head "https://github.com/bpradana/pipec.git", branch: "main"
  license "MIT"

  depends_on "go" => :build

  def install
    system "go", "build", *std_go_args
    if which("pc") || (HOMEBREW_PREFIX/"bin/pc").exist?
      opoo "Skipping shortcut because pc already exists"
    else
      bin.install_symlink "pipec" => "pc"
    end
    generate_completions_from_executable(bin/"pipec", "completion")
    (man1/"pipec.1").write Utils.safe_popen_read(bin/"pipec", "man")
  end

  test do
    assert_equal "2", pipe_output("#{bin}/pipec wc -l", "alpha\nbeta\n").strip
  end
end
