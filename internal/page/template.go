package page

import "html/template"

const pageHTML = pageHTMLHead + pageHTMLBody

var pageTemplate = template.Must(template.New("policy-page").Parse(pageHTML))
