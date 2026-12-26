<mjml>
  <mj-head>
    <mj-title>{{ .Campaign.Subject }}</mj-title>
    <mj-attributes>
      <mj-text font-size="16px" line-height="1.5" />
    </mj-attributes>
  </mj-head>
  <mj-body background-color="#F0F1F3">
    {{ template "content" . }}
    <mj-section>
      <mj-column>
        <mj-text align="center" font-size="12px">
          <a href="{{ UnsubscribeURL }}">{{ L.T "email.unsub" }}</a>
          &nbsp;&nbsp;
          <a href="{{ MessageURL }}">{{ L.T "email.viewInBrowser" }}</a>
          {{ TrackView }}
        </mj-text>
      </mj-column>
    </mj-section>
  </mj-body>
</mjml>
