using System.ServiceProcess;
using System.Text.Json;
using QRCoder;
using WolAgent;

namespace WolAgentGui;

public sealed class MainForm : Form
{
    private const string InstalledSettingsPath = @"C:\Program Files\WolAgent\appsettings.json";

    private readonly PictureBox _qrPictureBox;
    private readonly Label _statusLabel;
    private readonly Label _hostInfoLabel;
    private readonly Label _configPathLabel;
    private readonly TextBox _apiKeyTextBox;
    private readonly Button _copyButton;
    private readonly Button _refreshButton;

    public MainForm()
    {
        Text = "WOL Agent — API Key QR Code";
        StartPosition = FormStartPosition.CenterScreen;
        FormBorderStyle = FormBorderStyle.FixedDialog;
        MaximizeBox = false;
        ClientSize = new Size(380, 515);
        BackColor = Color.FromArgb(245, 244, 240);
        Font = new Font("Microsoft JhengHei UI", 9.5f, FontStyle.Regular);

        var qrPanel = new Panel
        {
            Location = new Point(55, 20),
            Size = new Size(270, 270),
            BackColor = Color.White,
            BorderStyle = BorderStyle.FixedSingle,
        };

        _qrPictureBox = new PictureBox
        {
            Dock = DockStyle.Fill,
            SizeMode = PictureBoxSizeMode.Zoom,
            Padding = new Padding(10),
        };
        qrPanel.Controls.Add(_qrPictureBox);

        var hintLabel = new Label
        {
            Location = new Point(20, 298),
            Size = new Size(340, 22),
            TextAlign = ContentAlignment.MiddleCenter,
            ForeColor = Color.FromArgb(85, 90, 96),
            Text = "使用手機 App 設定頁「掃描 QR」即可自動填入",
        };

        _statusLabel = new Label
        {
            Location = new Point(24, 330),
            Size = new Size(332, 22),
            ForeColor = Color.FromArgb(35, 39, 45),
        };

        _hostInfoLabel = new Label
        {
            Location = new Point(24, 354),
            Size = new Size(332, 22),
            ForeColor = Color.FromArgb(85, 90, 96),
        };

        var apiKeyTitle = new Label
        {
            Location = new Point(24, 386),
            Size = new Size(332, 20),
            Text = "API Key",
            ForeColor = Color.FromArgb(50, 54, 60),
        };

        _apiKeyTextBox = new TextBox
        {
            Location = new Point(24, 408),
            Size = new Size(256, 28),
            ReadOnly = true,
            BackColor = Color.White,
            Font = new Font("Consolas", 9.5f, FontStyle.Regular),
        };

        _copyButton = new Button
        {
            Location = new Point(288, 407),
            Size = new Size(68, 28),
            Text = "複製",
            FlatStyle = FlatStyle.System,
        };
        _copyButton.Click += (_, _) => CopyApiKey();

        _configPathLabel = new Label
        {
            Location = new Point(24, 444),
            Size = new Size(332, 20),
            ForeColor = Color.FromArgb(120, 124, 130),
            Font = new Font("Microsoft JhengHei UI", 8f, FontStyle.Regular),
            AutoEllipsis = true,
        };

        _refreshButton = new Button
        {
            Location = new Point(24, 472),
            Size = new Size(332, 30),
            Text = "重新整理",
            FlatStyle = FlatStyle.System,
        };
        _refreshButton.Click += (_, _) => LoadAndRender();

        Controls.AddRange(
        [
            qrPanel,
            hintLabel,
            _statusLabel,
            _hostInfoLabel,
            apiKeyTitle,
            _apiKeyTextBox,
            _copyButton,
            _configPathLabel,
            _refreshButton,
        ]);

        Load += (_, _) => LoadAndRender();
    }

    private void LoadAndRender()
    {
        var serviceStatus = GetServiceStatusText();
        _statusLabel.Text = $"背景服務（WolAgent）：{serviceStatus}";

        var settingsPath = LocateSettingsFile();
        var (apiKey, configuredMac) = ReadSettings(settingsPath);
        var mac = NetworkMacResolver.Resolve(configuredMac);
        var hostname = Environment.MachineName;

        _hostInfoLabel.Text = $"主機：{hostname}  |  MAC：{(string.IsNullOrEmpty(mac) ? "未偵測" : mac)}";
        _configPathLabel.Text = settingsPath is not null
            ? $"設定檔：{settingsPath}"
            : "找不到 appsettings.json（請先以系統管理員執行 agent\\install.ps1）";

        _apiKeyTextBox.Text = apiKey;
        _copyButton.Enabled = !string.IsNullOrWhiteSpace(apiKey);

        var oldImage = _qrPictureBox.Image;
        _qrPictureBox.Image = null;
        oldImage?.Dispose();

        if (string.IsNullOrWhiteSpace(apiKey))
        {
            _apiKeyTextBox.PlaceholderText = "尚未產生 API Key，請先執行 install.ps1";
            return;
        }

        var payload = JsonSerializer.Serialize(new
        {
            apiKey,
            mac,
            hostname,
        });

        using var generator = new QRCodeGenerator();
        using var data = generator.CreateQrCode(payload, QRCodeGenerator.ECCLevel.M);
        var pngQr = new PngByteQRCode(data);
        var pngBytes = pngQr.GetGraphic(8);
        using var ms = new MemoryStream(pngBytes);
        using var tmp = Image.FromStream(ms);
        _qrPictureBox.Image = new Bitmap(tmp);
    }

    private void CopyApiKey()
    {
        if (string.IsNullOrWhiteSpace(_apiKeyTextBox.Text)) return;
        Clipboard.SetText(_apiKeyTextBox.Text);
        _copyButton.Text = "已複製";
        var timer = new System.Windows.Forms.Timer { Interval = 1500 };
        timer.Tick += (_, _) =>
        {
            _copyButton.Text = "複製";
            timer.Stop();
            timer.Dispose();
        };
        timer.Start();
    }

    private static string GetServiceStatusText()
    {
        try
        {
            using var sc = new ServiceController("WolAgent");
            return sc.Status switch
            {
                ServiceControllerStatus.Running => "執行中",
                ServiceControllerStatus.Stopped => "已停止",
                ServiceControllerStatus.StartPending => "啟動中",
                ServiceControllerStatus.StopPending => "停止中",
                _ => sc.Status.ToString(),
            };
        }
        catch
        {
            return "尚未安裝";
        }
    }

    private static string? LocateSettingsFile()
    {
        var candidates = new[]
        {
            InstalledSettingsPath,
            Path.Combine(AppContext.BaseDirectory, "appsettings.json"),
            Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "..", "..", "..", "..", "agent", "appsettings.json")),
        };

        return candidates.FirstOrDefault(File.Exists);
    }

    private static (string ApiKey, string? Mac) ReadSettings(string? path)
    {
        if (path is null) return (string.Empty, null);
        try
        {
            using var doc = JsonDocument.Parse(File.ReadAllText(path));
            var root = doc.RootElement;

            var apiKey = ReadStringProperty(root, "ApiKey");
            if (string.IsNullOrWhiteSpace(apiKey))
            {
                apiKey = ReadStringProperty(root, "Token");
            }
            var mac = ReadStringProperty(root, "Mac");
            return (apiKey ?? string.Empty, mac);
        }
        catch
        {
            return (string.Empty, null);
        }
    }

    private static string? ReadStringProperty(JsonElement root, string name)
    {
        if (root.TryGetProperty(name, out var prop) && prop.ValueKind == JsonValueKind.String)
        {
            return prop.GetString()?.Trim();
        }
        return null;
    }
}
